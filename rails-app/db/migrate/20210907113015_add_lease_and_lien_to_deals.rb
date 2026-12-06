class AddLeaseAndLienToDeals < ActiveRecord::Migration[6.1]
  def change
    add_column :deals, :lessor_name, :string
    add_column :deals, :lienholder_name, :string
    add_column :deals, :lienholder_elt_id, :string
  end
end
